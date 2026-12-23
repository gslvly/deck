(comment) @comment
"export" @keyword
(name) @property
[(string) (text)] @string
(escape) @escape
((value . (text) @number .) (#match? @number "^([-+]?[0-9][0-9_]*(\\.[0-9_]+)?|true|false)$"))
(variable) @variable
