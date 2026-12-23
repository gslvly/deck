(comment) @comment
(section) @definition
(setting (name) @property)
[(string) (value)] @string
((value) @number (#match? @number "^\\s*([-+]?\\d+(\\.\\d+)?|true|false|on|off|yes|no)$"))
