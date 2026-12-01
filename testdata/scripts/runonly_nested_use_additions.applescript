set s to do shell script "echo hi"
on g()
	script inner
		use framework "Foundation"
		on h()
			return current application's NSString's stringWithString:"x"
		end h
	end script
	return inner's h()
end g
