; 在官方规则后面，优先
"assert" @keyword.control
(dotted_identifier (identifier) (identifier) @property)
(shebang) @comment
(quoted_identifier) @string
((identifier) @type (#match? @type "^[A-Z][A-Za-z\\d]*[a-z][A-Za-z\\d]*$"))
((identifier) @keyword (#match? @keyword "^(public|private|protected|static|final|abstract)$"))
((juxt_function_call function: (identifier) @keyword.control) (#eq? @keyword.control "throw"))
(groovy_import (qualified_name (identifier) @namespace))
(function_definition function: (identifier) @definition)
(function_declaration function: (identifier) @definition)
(class_definition name: (identifier) @definition)
