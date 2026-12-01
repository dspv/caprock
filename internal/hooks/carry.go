package hooks

// CarryKeys copies each of keys that the settings file at from sets into the
// settings file at to, where to does not set it already: a preference of the
// user's own settings follows them into another configuration directory
// without overriding a choice made there. It reports whether to changed. A
// missing from is nothing to carry; an unparsable to is refused, never
// overwritten. to is backed up once before the first write, as every other
// write here is.
func CarryKeys(from, to string, keys []string) (bool, error) {
	src, err := readSettings(from)
	if err != nil {
		return false, err
	}
	dst, err := readSettings(to)
	if err != nil {
		return false, err
	}
	changed := false
	for _, k := range keys {
		v, ok := src.Get(k)
		if !ok {
			continue
		}
		if _, set := dst.Get(k); set {
			continue
		}
		dst.Set(k, v)
		changed = true
	}
	if !changed {
		return false, nil
	}
	if _, err := backupOnce(to); err != nil {
		return false, err
	}
	if err := writeSettings(to, dst); err != nil {
		return false, err
	}
	return true, nil
}
