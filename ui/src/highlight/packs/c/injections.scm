; 宏的内容语法里是一整块，交给 cmacro 切词
((preproc_arg) @injection.content (#set! injection.language "cmacro"))
((macro_arg) @injection.content (#set! injection.language "cmacro"))
