(comment) @comment
((word) @number (#match? @number "^(=?[0-9][0-9.]*[BDGHKMSTbdghkmst]?|on|off|true|false)$"))
(directive name: (word) @property)
(directive name: (word) @keyword (block))
((directive name: (word) @keyword.control) (#match? @keyword.control "^(if|return|break)$"))
["location" "map" "geo" "types" "split_clients" "charset_map"] @keyword
(lua name: (word) @keyword)
[(string) (regex) (pattern)] @string
(variable) @variable
(escape) @escape
