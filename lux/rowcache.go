package lux

// objTag tags every lux.Cached entry built on one object.
func objTag(name, ref string) string { return "obj/" + name + "/" + ref }

func rowKey(name, ref string) string { return "row/" + name + "/" + ref }

// dropCached forgets everything cached for one object: its row and every lux.Cached entry it is
// a dep of.
func (a *App) dropCached(name, ref string) {
	a.rows.Delete(objTag(name, ref), rowKey(name, ref))
}
