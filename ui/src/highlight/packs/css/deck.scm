; 在官方规则后面，优先
["and" "or" "not" "only"] @keyword
[(tag_name) (class_name) (id_name) (nesting_selector) (universal_selector) (from) (to)] @type
(pseudo_element_selector ["::" (tag_name)] @type)
(pseudo_class_selector [":" (class_name)] @type)
(class_selector "." @type)
(id_selector "#" @type)
(keyframes_name) @definition
[(plain_value) ((call_expression (function_name) @_name (arguments (plain_value) @string)) (#eq? @_name "url"))
(color_value) (unit)] @number
((call_expression (function_name) @_name (arguments (plain_value) @string)) (#eq? @_name "url"))
(color_value "#" @number)
((plain_value) @variable (#match? @variable "^--"))
(keyframe_block [(integer_value) (float_value)] @type)
