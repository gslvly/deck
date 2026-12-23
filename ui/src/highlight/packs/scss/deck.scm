; 语法是自己写的，没有官方规则
(comment) @comment
[(class) (id) (placeholder) (tag) (pseudo_name) (name_part) (nesting) (universal) (percentage)] @type
[(property) (attribute_name)] @property
[(property (name_part) @property) (attribute_selector (name_part) @property)]
[(number) (color) (plain_value)] @number
[(string) (url_content)] @string
(escape) @escape
(function_name) @function
[(variable) (module)] @variable
((plain_value) @variable (#match? @variable "^--"))
((plain_value) @keyword (#match? @keyword "^(and|or|not|only)$"))
(flag) @keyword
(arguments (plain_value) @property . ":")
((at_statement (at_keyword) @_at (plain_value) @function) (#eq? @_at "@include"))

(at_keyword) @keyword
((at_keyword) @keyword.control (#match? @keyword.control "^@(if|else|each|for|while|return)$"))
((at_statement (at_keyword) @_at (plain_value) @keyword) (#match? @_at "^@(use|forward)$") (#match? @keyword "^(as|with|show|hide)$"))
((at_rule (at_keyword) @_at (plain_value) @keyword) (#match? @_at "^@(each|for|else|include)$") (#match? @keyword "^(in|from|through|to|if|using)$"))
((at_rule (at_keyword) @_at . (plain_value) @definition) (#match? @_at "^@(mixin|function|(-[a-z]+-)?keyframes)$"))
((at_rule (at_keyword) @_at . (function_call (function_name) @definition)) (#match? @_at "^@(mixin|function)$"))
((at_rule (at_keyword) @_at . (plain_value) @function) (#eq? @_at "@include"))
