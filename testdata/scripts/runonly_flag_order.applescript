set r to display dialog "x" default answer "a" hidden answer false buttons {"OK"} giving up after 1
set r to choose from list {"A"} multiple selections allowed false empty selection allowed true
set r to choose from list {"A"} empty selection allowed true multiple selections allowed false
on f given a:a, b:b, c:c
	return a
end f
on g from x given a:a, b:b
	return a
end g
f given a:false, b:true, c:3
f given c:3, a:false, b:true
g from false given a:1
