use framework "Foundation"
use scripting additions
set L to {1, 2}
set a to current application's NSArray's arrayWithArray:L
repeat with x in L
	if a's containsObject:x then
		log 1
	else if a's containsObject:2 then
		log 2
	end if
	if a's containsObject:x then log 3
	if (items of L whose it > 1) = {} then log 4
	if L whose it > 1 then log 5
	repeat while a's containsObject:x
		exit repeat
	end repeat
end repeat
if a's containsObject:1 then log 6
repeat with x in L
	repeat until a's containsObject:x
		exit repeat
	end repeat
	repeat a's |count|() times
		exit repeat
	end repeat
	repeat with y in a's arrayByAddingObject:3
		exit repeat
	end repeat
	repeat with i from 1 to a's indexOfObject:2
		exit repeat
	end repeat
	tell (a's objectAtIndex:0) to log 1
	copy (a's objectAtIndex:0) to z
	set z to not a's containsObject:x
	error a's objectAtIndex:0
end repeat
repeat with y in a's arrayByAddingObject:3
	exit repeat
end repeat
repeat with i from 1 to a's indexOfObject:2
	exit repeat
end repeat
repeat until a's containsObject:1
	exit repeat
end repeat
repeat with x in L
	log a's objectAtIndex:0
	display dialog a's objectAtIndex:0
	set z to {a's objectAtIndex:0}
	set z to 1 + (a's indexOfObject:2)
	set z to a's indexOfObject:2
	return a's indexOfObject:2
end repeat
repeat with i from (a's indexOfObject:2) to (a's indexOfObject:2) by (a's indexOfObject:2)
	exit repeat
end repeat
repeat with x in L
	repeat a's indexOfObject:2 times
		exit repeat
	end repeat
	display dialog "x" default answer a's objectAtIndex:0
	display dialog "x" default answer (a's objectAtIndex:0) buttons {"OK"}
	set z to a's objectAtIndex:(a's indexOfObject:2)
	set z to a's objectAtIndex:0 inRange:(a's indexOfObject:2)
	set end of L to a's objectAtIndex:0
	if a's containsObject:x then set z to a's objectAtIndex:0
	set z to a's |count|()
	set z to text of x
	error "x" number a's indexOfObject:2
end repeat
