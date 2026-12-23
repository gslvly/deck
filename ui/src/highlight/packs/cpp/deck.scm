; 在 C 的规则后面，优先
["catch" "co_await" "co_return" "co_yield" "throw" "try"] @keyword.control
["decltype" "operator" "static_assert"] @keyword
(default_method_clause "default" @keyword)
(namespace_identifier) @namespace
(function_declarator declarator: [(field_identifier) (operator_name)] @definition)
(destructor_name (identifier) @definition)
(function_declarator declarator: (qualified_identifier name: [(identifier) (operator_name)] @definition))
(class_specifier name: (type_identifier) @definition body: (_))
(alias_declaration name: (type_identifier) @definition)
(namespace_definition name: (namespace_identifier) @definition)
(enumerator name: (identifier) @constant)
