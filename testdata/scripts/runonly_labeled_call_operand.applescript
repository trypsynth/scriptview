on m from L given handler:h
	return L
end m
on t(x)
	return x
end t
set a to (m from {1} given handler:t) as text
set b to (m from {1} given handler:t) & "x"
set c to "x" & (m from {1} given handler:t)
