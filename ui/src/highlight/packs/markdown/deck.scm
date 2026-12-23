(inline) @text
(pipe_table_cell) @text
(pipe_table_header (pipe_table_cell) @bold)
[(atx_heading) (setext_heading)] @definition
(atx_heading (inline) @definition)
(setext_heading (paragraph (inline) @definition))
[(code_fence_content) (indented_code_block)] @text
(info_string) @keyword
[(block_quote_marker) (block_continuation)] @comment
[(list_marker_plus) (list_marker_minus) (list_marker_star) (list_marker_dot) (list_marker_parenthesis) (task_list_marker_checked) (task_list_marker_unchecked)] @keyword.control
(link_reference_definition (link_label) @property)
(link_reference_definition (link_destination) @link)
(link_reference_definition (link_title) @string)
