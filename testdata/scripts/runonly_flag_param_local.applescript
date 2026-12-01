on f1 from a : 1 without b
	set z to 2
	return {a, b, z}
end f1
on f2 from a without b
	set z to 2
	return {a, b, z}
end f2
on f3 from a given b:b
	set z to 2
	return {a, b, z}
end f3
on f4 from a given b:b : 3
	set z to 2
	return {a, b, z}
end f4
on f5 from a : 1 given b:b
	set z to 2
	return {a, b, z}
end f5
on f1 from a : 1 without b
	local a, b
	set z to 2
	return {a, b, z}
end f1
