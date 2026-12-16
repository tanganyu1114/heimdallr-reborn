package wire

import "reflect"

// WithoutNullCollections returns value with every nil slice and every nil map
// reachable from it replaced by an empty one.
//
// The SDK derives the output schema of a tool from the wire type of its
// answer, and jsonschema-go never marks an array or an object as nullable, so
// a nil slice or a nil map serializes to JSON null and the SDK rejects the
// answer as a protocol error before the caller ever sees it:
//
//	validating tool output: validating /properties/items:
//	type: <invalid reflect.Value> has type "null", want "array"
//
// A backend does answer with null for an empty collection (a group without
// hosts, a web server without proxied services, a configuration without
// fingerprints), so the transport normalizes the shape once for every tool
// instead of asking each converter to remember it.
//
// The walk copies every slice and every pointer it descends into, so the
// normalization never writes into a collection that is still shared with the
// domain model of the service layer or with the connectivity cache.
func WithoutNullCollections[T any](value T) T {
	flattenNilCollections(reflect.ValueOf(&value).Elem())
	return value
}

// flattenNilCollections replaces the nil collections of the fields of one
// addressable struct in place.
func flattenNilCollections(structValue reflect.Value) {
	for i := 0; i < structValue.NumField(); i++ {
		field := structValue.Field(i)
		// Unexported fields are neither serialized nor settable.
		if !field.CanSet() {
			continue
		}
		switch field.Kind() {
		case reflect.Slice:
			if field.IsNil() {
				field.Set(reflect.MakeSlice(field.Type(), 0, 0))
				continue
			}
			// Descend into a private copy: the backing array of the field is
			// still shared with whoever built the answer.
			detached := reflect.MakeSlice(field.Type(), field.Len(), field.Len())
			reflect.Copy(detached, field)
			field.Set(detached)
			flattenCollectionElements(field)
		case reflect.Map:
			if field.IsNil() {
				field.Set(reflect.MakeMap(field.Type()))
			}
			// The maps of this service are string to string, there is no
			// collection behind a value to normalize.
		case reflect.Pointer:
			flattenPointeeCollections(field)
		case reflect.Struct:
			flattenNilCollections(field)
		default:
			// Other kinds carry no collection to normalize.
		}
	}
}

// flattenCollectionElements replaces the nil collections of the elements of
// one addressable slice.
func flattenCollectionElements(sliceValue reflect.Value) {
	for i := 0; i < sliceValue.Len(); i++ {
		element := sliceValue.Index(i)
		switch element.Kind() {
		case reflect.Pointer:
			flattenPointeeCollections(element)
		case reflect.Struct:
			flattenNilCollections(element)
		case reflect.Slice:
			if element.IsNil() {
				element.Set(reflect.MakeSlice(element.Type(), 0, 0))
				continue
			}
			flattenCollectionElements(element)
		default:
			// Other kinds carry no collection to normalize.
		}
	}
}

// flattenPointeeCollections replaces the nil collections behind one addressable
// pointer.
//
// The pointee is copied before it is normalized: a pointer that came out of
// the inventory or out of the connectivity cache is shared with other
// requests.
func flattenPointeeCollections(pointerValue reflect.Value) {
	if pointerValue.IsNil() || !pointerValue.CanSet() {
		return
	}
	pointee := pointerValue.Elem()
	if pointee.Kind() != reflect.Struct {
		return
	}
	detached := reflect.New(pointee.Type()).Elem()
	detached.Set(pointee)
	pointerValue.Set(detached.Addr())
	flattenNilCollections(detached)
}
