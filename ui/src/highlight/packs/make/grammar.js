// Makefile 的语法，自己写的。现成的那份碰到 $(error ...) 这类写法会报错，注释和取值也常分错
// 一行一行认：指令、赋值、规则、命令；取值和命令里只认变量引用
module.exports = grammar({
  name: 'make',
  extras: () => [/[ \t\r\f\ufeff]/],
  rules: {
    document: ($) => seq(optional($._line), repeat(choice(seq('\n', optional($._line)), $.recipe))),
    _line: ($) => choice($.comment, $.assignment, $.rule, $.directive, $.define, $.head),
    comment: () => /#([^\\\n]|\\[^\n]|\\\n)*/,

    // 关键字要写在 _word 前面，两个都行时听前面的
    _condition: () => /-?include|sinclude|vpath|endif|(else[ \t]+)?ifn?(eq|def)|else/,
    _modifier: () => /(un)?export|undefine|override|private/,

    // 等号、冒号前面的一串，看到后面是哪个才知道是变量还是目标
    head: ($) => prec.right(repeat1(choice($._word, $._reference, $.continuation))),
    _word: () => /[^\s:=#$\\?+!&]+|[?+!&$]|\\[^\r\n]/,
    assignment: ($) => prec.right(seq($.head, $.assign, optional($._rest))),
    assign: () => choice('=', ':=', '::=', ':::=', '?=', '+=', '!='),
    rule: ($) => prec.right(seq($.head, choice(':', '::', '&:'), optional($._rest))),
    _rest: ($) => prec.right(repeat1(choice($._text, $._reference, $.continuation, $.comment))),
    _text: () => /[^\s$#\\]+|\\[^\r\n]|\$/,

    // 命令行：换行后面紧跟 Tab
    recipe: ($) => prec.right(seq(/\n\t[ \t]*/, optional($.prefix), optional(choice($.directive, $._command)))),
    prefix: () => token(prec(1, /[-+@]+/)),
    _command: ($) => prec.right(repeat1(choice($._shell, $._reference, $.continuation))),
    _shell: () => /[^\s$\\]+|\\[^\r\n]|\$/,

    directive: ($) => prec.right(choice(
      seq(alias($._condition, $.keyword), optional($._rest)),
      seq(alias($._modifier, $.keyword), optional(choice($.assignment, $.head, $.define))),
    )),
    define: ($) => prec.right(seq(
      alias('define', $.keyword), optional($.head), optional($.assign), optional($.comment),
      optional(seq($._newline, repeat($._body), optional(alias('endef', $.keyword)))),
    )),
    // 优先于普通换行：没写 endef 就一直算在里面
    _newline: () => token(prec(1, /\n[ \t]*/)),
    _body: ($) => choice($._newline, $._text, '#', $._reference, $.continuation),

    continuation: () => /\\\r?\n/,
    _reference: ($) => choice($.reference, $.automatic),
    automatic: () => /\$[^(){}\s]/,
    // 没关上的到行尾为止。( 和 { 不细分，当成一回事
    reference: ($) => prec.right(seq(/\$[({]/, choice($.arguments, optional($.name)), optional($._close))),
    name: ($) => prec.right(repeat1(choice($._name, $._reference))),
    _name: () => token(prec(1, /[^\s$(){}\\]+|\\[^\r\n]/)),
    arguments: ($) => prec.right(seq($.function, repeat($._argument))),
    function: () => token(prec(1, /[a-z][a-z-]*[ \t]+/)),
    _close: () => token(prec(1, /[)}]/)),
    _argument: ($) => choice($._name, '$', $._reference, $.continuation, $.group),
    group: ($) => prec.right(seq(token(prec(1, /[({]/)), repeat($._argument), optional($._close))),
  },
})
