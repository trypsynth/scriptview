global G1
global G2
script S
	on f()
		return G1
	end f
	script T
		on h()
			set G2 to 3
		end h
	end script
end script
on k()
	return 1
end k
