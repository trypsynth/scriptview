global g
script S
	on run
		set g to 1
	end run
end script
on run
	set g to 2
	run S
end run
