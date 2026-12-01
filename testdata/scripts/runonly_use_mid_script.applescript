property a : 1
on f()
	return a
end f
use framework "Foundation"
property this : a reference to current application
property NSDate : a reference to NSDate of this
on g()
	NSDate's |date|()'s timeIntervalSince1970()
end g
