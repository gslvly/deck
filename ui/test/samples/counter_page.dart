import 'dart:async';

import 'package:flutter/material.dart';

/// 计数的页面，见 [CounterState]。
///
/// ```dart
/// CounterPage(title: '计数')
/// ```
class CounterPage extends StatefulWidget {
  const CounterPage({super.key, required this.title});

  final String title;

  @override
  State<CounterPage> createState() => CounterState();
}

class CounterState extends State<CounterPage> {
  static const int limit = 10;
  int _count = 0;
  Timer? _timer;

  // 到上限就不加了
  Future<void> _add([int step = 1]) async {
    if (_count + step > limit) {
      return;
    }
    await Future.delayed(const Duration(milliseconds: 200));
    setState(() {
      _count += step;
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final style = Theme.of(context).textTheme.bodyLarge;
    return Scaffold(
      appBar: AppBar(title: Text(widget.title)),
      body: Column(
        children: [
          Text('点了 $_count 次\n', style: style),
          for (var i = 0; i < _count; i++) Text('${i * 1.5}'),
          _count == limit ? const Icon(Icons.done) : const SizedBox(),
        ],
      ),
      floatingActionButton: FloatingActionButton(onPressed: () => _add()),
    );
  }
}
