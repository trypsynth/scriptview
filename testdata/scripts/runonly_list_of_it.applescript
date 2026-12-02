tell application "System Events"
	tell process 1
		set x to {name, visible} of it
		set y to contents of [name, «property pvis»] of it
		set z to {name} of it
		set w to {name, visible}
	end tell
end tell
