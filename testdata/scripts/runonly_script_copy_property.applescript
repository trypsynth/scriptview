script main_foo
	script sub_foo
		property x : 5
	end script
	property sub1 : sub_foo
end script
set x of sub1 of main_foo to 88
