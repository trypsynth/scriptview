set L to {"a b"}
set r to {x:1, y:2}
copy r to {x:p, y:q}
set {x:p2, y:q2} to r
copy {1, 2} to {m, n}
on foo(a)
	return (get item 1 of a)'s as_text()
end foo
on bar(a)
	return (item 1 of a)'s as_text()
end bar
