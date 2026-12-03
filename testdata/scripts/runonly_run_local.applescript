script M
end script
on run
	local t
	copy M to t
	run t
	set g to 2
end run
on foo()
	set w to 1
end foo
