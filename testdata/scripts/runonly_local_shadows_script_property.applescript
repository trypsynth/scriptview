on mk()
	script T
		property p : 1
		on f()
			local p
			set p to 2
		end f
	end script
	return T
end mk
script S
end script
property q : S
on g()
	local q
	set q to 1
end g
