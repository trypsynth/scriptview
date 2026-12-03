use framework "Foundation"
use scripting additions

property parent : class "NSObject"
property names : {}

on run
	global selection
	set selection to "x"
	set r to "a b" & return & "c d"
	set {y, x} to {last word of first paragraph, word 2} of r
	set l to {{name:"n", file:"f"}}
	set {strName, oFile} to {|name|, file} of item 1 of l
	set t to time of my (current date)
	set b to button returned of my (display dialog "a")
	tell application "Finder"
		set n to name of (get item 1)
		set selection to {} of desktop
	end tell
end run

on getPassword(itemName)
	local password
	set password to do shell script "echo " & quoted form of itemName
	return password
end getPassword

on indexOf(sourceText, substring)
	considering case
		return offset of substring in sourceText
	end considering
end indexOf

on notify(msg)
	tell current application
		display notification msg
	end tell
end notify
