(* A comment with Windows line endings:
second line

after a blank line *)
set s to "one
two"
set r to {|type|:1, |specifier|:2, |any|:3, |rectangle|:4}
set t to type class of r
tell application "Calendar"
	set k to type class of calendar 1
	get {r's |type|, r's |specifier|, r's |any|}
end tell
tell application "Finder"
	get {«class obj », «class insl», «class ****», «class qdrt»}
end tell
tell application "TextEdit"
	get {r's |type|, r's |specifier|, type class}
end tell
property p : reference
script s2
	use application "System Events"
	property q : reference
end script
