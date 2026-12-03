package templatefunc

func PathAccessible(fn any) Provider {
	return New("pathAccessible", fn)
}
