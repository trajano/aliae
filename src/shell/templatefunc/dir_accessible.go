package templatefunc

func DirAccessible(fn any) Provider {
	return New("dirAccessible", fn)
}
