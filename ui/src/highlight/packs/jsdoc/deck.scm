; 只染标签、类型和参数名，其余跟着注释的颜色
(tag_name) @keyword
(tag ["{" (type) "}"] @type)
(tag [(identifier) (member_expression) (optional_identifier)] @property)
