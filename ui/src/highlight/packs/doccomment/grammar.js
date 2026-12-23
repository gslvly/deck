// 文档注释里的标记：@param x、{@link A#b}、[引用]、`代码`、<标签 属性="值">。Java、Kotlin、PHP、Dart、C# 共用，各用各的颜色规则
// 注释里什么都可能写，所以每一处都可以半截，不当成语法错误
module.exports = grammar({
  name: 'doccomment',
  extras: () => [/\s/],
  rules: {
    comment: ($) => repeat(choice($.tagged, $.element, $.reference, $.code, $.fence, $._word, $._other)),

    tagged: ($) => prec.right(seq($.tag, optional(seq($._subject, repeat(seq(token.immediate(/[|&]/), $._subject)))), optional(seq('#', optional($.member))))),
    tag: () => /@[A-Za-z][\w-]*/,
    _subject: ($) => prec.right(choice(seq($.path, optional($.subject)), $.subject)),
    // PHP 类名前面的命名空间
    path: () => token(prec(2, /\?|\??\\([A-Za-z_]\w*\\)*|\??([A-Za-z_]\w*\\)+/)),
    subject: () => token(prec(1, /[^\s@#{}\[\]<>`"(*|&?\\][^\s#{}\[\]<>`"(|&\\]*/)),
    // 带括号的才算方法
    member: () => token.immediate(/[$\w]+\s*\([^()\n]*\)/),

    element: ($) => prec.right(seq(choice('<', '</'), optional(seq($.name, repeat($.attribute), optional(choice('>', '/>')))))),
    name: () => token.immediate(/[A-Za-z][\w:.-]*/),
    attribute: ($) => prec.right(seq($.key, optional(seq(token.immediate('='), optional($.value))))),
    key: () => token(prec(2, /[A-Za-z_][\w:.-]*/)),
    value: () => token.immediate(/"[^"\n]*"|'[^'\n]*'/),

    reference: () => /\[[^\[\]\n]*\]/,
    code: () => /`[^`\n]+`/,

    // Dart 的代码块，每行前面有 ///
    fence: ($) => prec.right(seq('```', optional($.info), repeat(choice($._lead, $.line)), optional('```'))),
    info: () => token.immediate(/[^\n`]+/),
    _lead: () => token(prec(1, '///')),
    line: () => /[^\s`][^\n`]*/,

    _word: () => /[^\s@#{}\[\]<>`"(*][^\s#{}\[\]<>`"(]*/,
    _other: () => choice('>', '/>', '=', '#', /[^\s]/),
  },
})
