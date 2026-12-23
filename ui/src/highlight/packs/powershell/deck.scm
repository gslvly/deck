(comment) @comment
(string_literal) @string
(expandable_string_literal [(variable) (sub_expression)] @none)
(expandable_here_string_literal [(variable) (sub_expression)] @none)
[(integer_literal) (real_literal)] @number
["param" "dynamicparam" "begin" "process" "end" "in" "data" "inlinescript" "parallel" "sequence" "function" "filter" "workflow"] @keyword
["if" "elseif" "else" "switch" "foreach" "for" "while" "do" "until" "break" "continue" "throw" "return" "exit" "trap" "try" "catch" "finally"] @keyword.control
; class、enum 这两个词语法树里没有，染不了
(class_statement (simple_name) @type)
(class_statement . (simple_name) @definition)
(enum_statement . (simple_name) @definition)
(enum_member (simple_name) @constant)
([(variable) (generic_token)] @constant (#match? @constant "^\\$(?i:null|true|false)$"))
((variable) @keyword (#match? @keyword "^\\$(?i:this)$"))
(type_spec) @type
(attribute (attribute_name) @attribute)
(hash_entry (key_expression) @property)
(comparison_operator) @keyword
["-and" "-or" "-xor" "-not"] @keyword
(command_parameter) @property
(attribute_argument (simple_name) @property)
(command_name) @function
(member_access (member_name) @property)
(invokation_expression (member_name) @function)
(function_name) @definition
(class_method_definition (simple_name) @definition)
