on mk(N)
	script
		property result : {}
	end script
	tell the result
		if N > 0 then return 1
		set end of its result to N
		it
	end tell
end mk
