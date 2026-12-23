(text) @text
(comment) @comment
(doctype) @keyword
(tag_name) @tag
[(attribute_name) (directive_name) (directive_value) (directive_modifier)] @attribute
[(quoted_attribute_value) (attribute_value)] @string
; 指令的引号里是代码
(directive_attribute (quoted_attribute_value) @none)
(directive_attribute (quoted_attribute_value (attribute_value) @none))
((directive_name) @keyword.control (#match? @keyword.control "^v-(if|else|else-if|for)$"))
