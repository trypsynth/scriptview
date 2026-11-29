use framework "Foundation"
on foo:x
	return x
end foo: -- one
on bar:x
	return x
end bar: # two
on baz:x
	return x
end baz: (* three *)
on q(x)
	return x
end q -- four
set y to my foo:1 -- five
