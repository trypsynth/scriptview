use framework "Foundation"
set a to current application's NSArray's arrayWithArray:{1}
set c to a's ¬
	objectAtIndex_inRange_(0, 1)
set c to a's ¬
	¬
		objectAtIndex_inRange_(0, 1)
set c to a's ¬
	¬
		objectAtIndex:0 inRange:1
to _notify:n
	return n
end _notify:
to __two:n
	return n
end __two:
to _a:x b:y
	return x
end _a:b:
my _a:1 b:2
on __(x)
	return x
end __
to __two__(x)
	return x
end __two__
