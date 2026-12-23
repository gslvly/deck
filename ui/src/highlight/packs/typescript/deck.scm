; 在最后，优先
[(interface_declaration name: (_) @definition) (type_alias_declaration name: (_) @definition) (enum_declaration name: (_) @definition) (abstract_class_declaration name: (_) @definition)
 (function_signature name: (_) @definition) (method_signature name: (property_identifier) @definition) (abstract_method_signature name: (property_identifier) @definition)
 (public_field_definition name: (property_identifier) @definition value: (arrow_function))]
[(enum_body name: (property_identifier) @constant) (enum_assignment name: (property_identifier) @constant)]
; await a.b<T>() 和 !a.b<T>() 会被解析成先 await、先取反再调用，补上函数名
(call_expression function: [(await_expression [(identifier) @function (member_expression property: (property_identifier) @function)])
  (unary_expression argument: [(identifier) @function (member_expression property: (property_identifier) @function)])])
