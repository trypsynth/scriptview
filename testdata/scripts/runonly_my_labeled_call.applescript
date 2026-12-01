on offset of x in L
	return 1
end offset
on min:L
	return 1
end min:
tell {3}
	set [i] to my (offset of (my min:it) in it)
end tell
