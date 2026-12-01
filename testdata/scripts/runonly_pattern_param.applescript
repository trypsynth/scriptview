on make at {year:y, month:m} given tm:{hours:h, minutes:mm} : {hours:0, minutes:0}
	return y + m + h + mm
end make
on mk2 at {a, b}
	return a
end mk2
make at {year:1, month:2} given tm:{hours:3, minutes:4}
