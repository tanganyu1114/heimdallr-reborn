package cache

import (
	"context"
	"sync"
	"time"

	metav1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_api/store/v1"

	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration"
	utilsV3 "github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/utils"
	"github.com/marmotedu/errors"
)

type cacheStore struct {
	next           storev1.Factory
	cache          *groupsCache
	expireDuration time.Duration

	// connectivitySettings builds the connectivity answer cache lazily, so a
	// cacheStore assembled by hand stays usable without a constructor.
	connectivitySettings ConnectivitySettings
	connectivityOnce     sync.Once
	connectivityStore    *connectivityCache
}

// connectivity returns the connectivity answer cache of the store, building
// it on first use.
func (c *cacheStore) connectivity() *connectivityCache {
	if c == nil {
		return nil
	}
	c.connectivityOnce.Do(func() {
		c.connectivityStore = newConnectivityCache(c.connectivitySettings)
	})
	return c.connectivityStore
}

func (c *cacheStore) AgentInfos() storev1.AgentInfoStore {
	return c.next.AgentInfos()
}

func (c *cacheStore) Groups() storev1.GroupStore {
	return newGroupStore(c)
}

func (c *cacheStore) Hosts() storev1.HostStore {
	return newHostStore(c)
}

func (c *cacheStore) WebServerConfigs() storev1.WebServerConfigStore {
	return newWebServerConfigStore(c)
}

func (c *cacheStore) WebServerLogWatchers() storev1.WebServerLogWatcherStore {
	return c.next.WebServerLogWatchers()
}

func (c *cacheStore) WebServerStatistics() storev1.WebServerStatisticsStore {
	return newWebServerStatisticsStore(c)
}

func (c *cacheStore) WebServerBinCMD() storev1.WebServerBinCMDStore {
	return c.next.WebServerBinCMD()
}

func (c *cacheStore) Close() error {
	if conn := c.connectivity(); conn != nil {
		conn.Close()
	}
	return c.next.Close()
}

func (c *cacheStore) GetConfig(ctx context.Context, opts metav1.WebServerOptions) (configuration.NginxConfig, utilsV3.ConfigFingerprinter, error) {
	cache := c.cache.GetGroup(opts.GroupID).GetHost(opts.HostID).GetConfigCache(opts.ServerName)
	if cache.available() && !cache.hasExpired(c.expireDuration) {
		// get config from the local cache
		return cache.config, cache.ofp, nil
	}
	// get config from the next `WebServerConfigs` store
	config, ofp, err := c.next.WebServerConfigs().GetConfig(ctx, opts)
	if err != nil {
		return nil, nil, err
	}
	return config, ofp, cache.refresh(config, ofp)
}

func (c *cacheStore) ReleaseConfigCache(opts metav1.WebServerOptions) {
	c.cache.GetGroup(opts.GroupID).GetHost(opts.HostID).GetConfigCache(opts.ServerName).release()
	// The connectivity answers of a server were probed from its configuration,
	// so a write to that configuration invalidates all of them.
	if conn := c.connectivity(); conn != nil {
		conn.InvalidateServer(ConnectivityServerKey(opts.GroupID, opts.HostID, opts.ServerName))
	}
}

type groupsCache struct {
	cache  map[uint]*hostsCache
	locker *sync.RWMutex
}

func (g *groupsCache) GetGroup(groupid uint) *hostsCache {
	g.locker.RLock()
	defer g.locker.RUnlock()
	if _, has := g.cache[groupid]; !has {
		g.cache[groupid] = &hostsCache{
			cache: make(map[uint]*serversCache),
			lock:  new(sync.RWMutex),
		}
	}
	return g.cache[groupid]
}

func (g *groupsCache) ReleaseGroup(groupid uint) *groupsCache {
	g.locker.Lock()
	defer g.locker.Unlock()
	delete(g.cache, groupid)
	return g
}

type hostsCache struct {
	cache map[uint]*serversCache
	lock  *sync.RWMutex
}

func (h *hostsCache) GetHost(hostid uint) *serversCache {
	h.lock.RLock()
	defer h.lock.RUnlock()
	if _, has := h.cache[hostid]; !has {
		h.cache[hostid] = &serversCache{
			cache: make(map[string]*nginxConfigCache),
			lock:  new(sync.RWMutex),
		}
	}
	return h.cache[hostid]
}
func (h *hostsCache) ReleaseHost(hostid uint) *hostsCache {
	h.lock.Lock()
	defer h.lock.Unlock()
	delete(h.cache, hostid)
	return h
}

type serversCache struct {
	cache map[string]*nginxConfigCache
	lock  *sync.RWMutex
}

func (s *serversCache) GetConfigCache(servername string) *nginxConfigCache {
	s.lock.RLock()
	defer s.lock.RUnlock()
	if _, has := s.cache[servername]; !has {
		s.cache[servername] = &nginxConfigCache{rwLocker: new(sync.RWMutex)}
	}
	return s.cache[servername]
}

func (s *serversCache) ReleaseConfigCache(servername string) *serversCache {
	s.lock.Lock()
	defer s.lock.Unlock()
	delete(s.cache, servername)
	return s
}

type nginxConfigCache struct {
	config configuration.NginxConfig
	ofp    utilsV3.ConfigFingerprinter

	rwLocker *sync.RWMutex
}

func (c *nginxConfigCache) isDiff(fp utilsV3.ConfigFingerprints) bool {
	c.rwLocker.RLock()
	defer c.rwLocker.RUnlock()
	return c.ofp == nil || c.ofp.Diff(fp)
}

func (c *nginxConfigCache) hasExpired(expireDuration time.Duration) bool {
	c.rwLocker.RLock()
	defer c.rwLocker.RUnlock()
	return c.config == nil || c.config.UpdatedTimestamp().Add(expireDuration).Before(time.Now())
}

func (c *nginxConfigCache) release() {
	c.rwLocker.Lock()
	defer c.rwLocker.Unlock()
	c.config = nil
	c.ofp = nil
}

func (c *nginxConfigCache) available() bool {
	c.rwLocker.RLock()
	defer c.rwLocker.RUnlock()
	return c.config != nil && c.ofp != nil
}

func (c *nginxConfigCache) refresh(config configuration.NginxConfig, ofp utilsV3.ConfigFingerprinter) error {
	c.release()
	if config == nil {
		return errors.New("refresh into a nil config")
	}
	c.rwLocker.Lock()
	defer c.rwLocker.Unlock()
	c.config = config
	c.ofp = ofp
	return nil
}

// GetCacheStore decorates the given store factory with the configuration cache
// and the connectivity answer cache. Without an explicit connectivity setting
// the documented defaults apply.
func GetCacheStore(nextstore storev1.Factory, cacheExpireDur time.Duration, settings ...ConnectivitySettings) storev1.Factory {
	connectivitySettings := DefaultConnectivitySettings()
	if len(settings) > 0 {
		connectivitySettings = settings[0]
	}
	return &cacheStore{
		next: nextstore,
		cache: &groupsCache{
			cache:  make(map[uint]*hostsCache),
			locker: new(sync.RWMutex),
		},
		expireDuration:       cacheExpireDur,
		connectivitySettings: connectivitySettings,
	}
}
