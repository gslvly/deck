(comment) @comment
[(string_scalar) (double_quote_scalar) (single_quote_scalar) (block_scalar)] @string
(escape_sequence) @escape
[(integer_scalar) (float_scalar) (boolean_scalar) (null_scalar) (timestamp_scalar)] @number
[(anchor) (alias) (tag)] @type
(_ key: (flow_node [(plain_scalar (_) @property) (double_quote_scalar) @property (single_quote_scalar) @property]))
