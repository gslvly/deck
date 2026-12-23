; 语法是自己写的，没有官方规则
(comment) @comment
[(class) (id) (tag) (pseudo_name) (name_part) (nesting) (universal) (percentage)] @type
[(property) (attribute_name) (property (name_part) @property)] @property
[(number) (color) (plain_value)] @number
[(string) (url_content) (escaped "~")] @string
(escape) @escape
(function_name) @function
[(variable) (variable_name)] @variable
((plain_value) @variable (#match? @variable "^--"))
((plain_value) @keyword (#match? @keyword "^(and|or|not|only)$"))
(important) @keyword
(mixin_call [(class) (id)] @function)
(selectors . (class) @definition . (arguments) .)
(selectors . (class) @definition . (arguments) . (guard) .)

[(at_keyword) "when"] @keyword
(at_rule (arguments (plain_value) @property . ":"))
((at_rule (at_keyword) @_at . (plain_value) @definition) (#match? @_at "keyframes$"))
((at_statement (at_keyword) @_at (arguments (plain_value) @keyword)) (#eq? @_at "@import"))
