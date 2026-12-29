import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';

import '../../core/api_client.dart';
import '../../core/library/models.dart';
import '../../l10n/gen/app_localizations.dart';
import 'item_collection.dart';
import 'services.dart';
import 'widgets.dart';

/// Search by name and content, as you type.
class SearchScreen extends StatefulWidget {
  const SearchScreen({super.key, required this.services, this.category});

  final BrowseServices services;
  final Category? category;

  static const debounce = Duration(milliseconds: 350);

  @override
  State<SearchScreen> createState() => _SearchScreenState();
}

class _SearchScreenState extends State<SearchScreen> {
  final TextEditingController _text = TextEditingController();
  Timer? _timer;
  CancelToken? _cancel;
  String _query = '';
  List<FileItem>? _results;
  ApiFailure? _error;
  bool _loading = false;

  void _changed(String value) {
    final q = value.trim();
    if (q == _query) return;
    _query = q;
    _timer?.cancel();
    _cancel?.cancel();
    if (q.isEmpty) {
      setState(() {
        _results = null;
        _error = null;
        _loading = false;
      });
      return;
    }
    setState(() => _loading = true);
    _timer = Timer(SearchScreen.debounce, _run);
  }

  Future<void> _run() async {
    final cancel = _cancel = CancelToken();
    try {
      final results = await widget.services.api.search(
        _query,
        category: widget.category,
        cancel: cancel,
      );
      if (!mounted || cancel != _cancel || cancel.isCancelled) return;
      setState(() {
        _results = results;
        _error = null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted || cancel != _cancel || cancel.isCancelled) return;
      setState(() {
        _results = null;
        _error = ApiFailure.from(e);
        _loading = false;
      });
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    _cancel?.cancel();
    _text.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final results = _results;
    return Scaffold(
      appBar: AppBar(
        title: TextField(
          key: const Key('search-field'),
          controller: _text,
          autofocus: true,
          textInputAction: TextInputAction.search,
          onChanged: _changed,
          decoration: InputDecoration(hintText: l10n.searchHint, isDense: true),
        ),
      ),
      body: Column(
        children: [
          SizedBox(
            height: 3,
            child: _loading ? const LinearProgressIndicator() : null,
          ),
          Expanded(
            child: _error != null
                ? Center(
                    child: ErrorNotice(
                      failure: _error!,
                      onRetry: () {
                        setState(() => _loading = true);
                        _run();
                      },
                    ),
                  )
                : results == null
                ? Center(
                    child: Padding(
                      padding: const EdgeInsets.all(24),
                      child: Text(
                        l10n.searchPrompt,
                        textAlign: TextAlign.center,
                      ),
                    ),
                  )
                : results.isEmpty
                ? Center(child: Text(l10n.searchEmpty))
                : ItemCollection(
                    services: widget.services,
                    items: results,
                    grid: false,
                    showLocation: true,
                  ),
          ),
        ],
      ),
    );
  }
}
