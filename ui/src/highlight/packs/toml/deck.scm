(comment) @comment
[(bare_key) (quoted_key)] @property
[(table [(bare_key) (quoted_key) (dotted_key)] @definition) (table_array_element [(bare_key) (quoted_key) (dotted_key)] @definition)]
[(table (dotted_key (_) @definition)) (table_array_element (dotted_key (_) @definition))]
(string) @string
(escape_sequence) @escape
[(integer) (float) (boolean) (offset_date_time) (local_date_time) (local_date) (local_time)] @number
