// Dockerfile 的语法，自己写的。只认指令、注释、字符串。RUN 后面的 shell 夹着续行和注释，不细分
const kw = (word) => new RegExp(word, 'i')
module.exports = grammar({
  name: 'docker',
  extras: () => [/[ \t\r\f\ufeff]/],
  rules: {
    document: ($) => seq(optional($._line), repeat(seq('\n', optional($._line)))),
    _line: ($) => choice($.comment, $.instruction, $._rest),
    comment: () => /#[^\n]*/,
    instruction: ($) => prec.right(seq(optional(alias($._onbuild, $.trigger)), choice($.from, seq($.keyword, optional($._rest))))),
    from: ($) => prec.right(seq(alias($._from, $.keyword), repeat(choice(alias($._as, $.keyword), $._piece)))),
    _onbuild: () => kw('ONBUILD'),
    _from: () => kw('FROM'),
    _as: () => kw('AS'),
    keyword: () => kw('ADD|ARG|CMD|COPY|ENTRYPOINT|ENV|EXPOSE|HEALTHCHECK|LABEL|MAINTAINER|RUN|SHELL|STOPSIGNAL|USER|VOLUME|WORKDIR'),
    _rest: ($) => prec.right(repeat1($._piece)),
    _piece: ($) => choice($.string, $.escape, $._continuation, $._text),
    // 反斜杠换行，接着的几行里可以夹注释和空行
    _continuation: ($) => prec.right(seq(/\\[ \t\r]*\n/, repeat(choice('\n', seq($.comment, '\n'))))),
    // 没关上的引号到行尾为止
    string: ($) => choice(
      prec.right(seq('"', repeat(choice($.escape, $._newline, token.immediate(prec(1, /[^"\\\n]+/)))), optional(token.immediate(prec(2, '"'))))),
      prec.right(seq("'", repeat(choice($.escape, $._newline, token.immediate(prec(1, /[^'\\\n]+/)))), optional(token.immediate(prec(2, "'"))))),
    ),
    _newline: () => token.immediate(prec(2, /\\[ \t\r]*\n/)),
    escape: () => /\\[^\s]/,
    _text: () => /[^\s"'\\]+|\\/,
  },
})
