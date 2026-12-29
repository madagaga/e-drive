//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:e_drive_api/src/model/node.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'search_hit.g.dart';

/// SearchHit
///
/// Properties:
/// * [spaceId] 
/// * [spaceName] 
/// * [parentPath] - Path of the folder that contains the node (`/` for the root of the space).
/// * [node] 
/// * [match] - What matched: the name of the node, or the text extracted from the document. Name matches are listed before content matches. Absent on favourites. 
/// * [snippet] - For a content match: a piece of the text around the matching words, which are wrapped in U+0002 (start) and U+0003 (end). It is plain text, never HTML: clients must escape it and only turn the two markers into highlights. The text of a document never contains these control characters. 
@BuiltValue()
abstract class SearchHit implements Built<SearchHit, SearchHitBuilder> {
  @BuiltValueField(wireName: r'space_id')
  String get spaceId;

  @BuiltValueField(wireName: r'space_name')
  String get spaceName;

  /// Path of the folder that contains the node (`/` for the root of the space).
  @BuiltValueField(wireName: r'parent_path')
  String get parentPath;

  @BuiltValueField(wireName: r'node')
  Node get node;

  /// What matched: the name of the node, or the text extracted from the document. Name matches are listed before content matches. Absent on favourites. 
  @BuiltValueField(wireName: r'match')
  SearchHitMatchEnum? get match;
  // enum matchEnum {  name,  content,  };

  /// For a content match: a piece of the text around the matching words, which are wrapped in U+0002 (start) and U+0003 (end). It is plain text, never HTML: clients must escape it and only turn the two markers into highlights. The text of a document never contains these control characters. 
  @BuiltValueField(wireName: r'snippet')
  String? get snippet;

  SearchHit._();

  factory SearchHit([void updates(SearchHitBuilder b)]) = _$SearchHit;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(SearchHitBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<SearchHit> get serializer => _$SearchHitSerializer();
}

class _$SearchHitSerializer implements PrimitiveSerializer<SearchHit> {
  @override
  final Iterable<Type> types = const [SearchHit, _$SearchHit];

  @override
  final String wireName = r'SearchHit';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    SearchHit object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'space_id';
    yield serializers.serialize(
      object.spaceId,
      specifiedType: const FullType(String),
    );
    yield r'space_name';
    yield serializers.serialize(
      object.spaceName,
      specifiedType: const FullType(String),
    );
    yield r'parent_path';
    yield serializers.serialize(
      object.parentPath,
      specifiedType: const FullType(String),
    );
    yield r'node';
    yield serializers.serialize(
      object.node,
      specifiedType: const FullType(Node),
    );
    if (object.match != null) {
      yield r'match';
      yield serializers.serialize(
        object.match,
        specifiedType: const FullType(SearchHitMatchEnum),
      );
    }
    if (object.snippet != null) {
      yield r'snippet';
      yield serializers.serialize(
        object.snippet,
        specifiedType: const FullType(String),
      );
    }
  }

  @override
  Object serialize(
    Serializers serializers,
    SearchHit object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required SearchHitBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'space_id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.spaceId = valueDes;
          break;
        case r'space_name':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.spaceName = valueDes;
          break;
        case r'parent_path':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.parentPath = valueDes;
          break;
        case r'node':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(Node),
          ) as Node;
          result.node.replace(valueDes);
          break;
        case r'match':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(SearchHitMatchEnum),
          ) as SearchHitMatchEnum;
          result.match = valueDes;
          break;
        case r'snippet':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.snippet = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  SearchHit deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = SearchHitBuilder();
    final serializedList = (serialized as Iterable<Object?>).toList();
    final unhandled = <Object?>[];
    _deserializeProperties(
      serializers,
      serialized,
      specifiedType: specifiedType,
      serializedList: serializedList,
      unhandled: unhandled,
      result: result,
    );
    return result.build();
  }
}

class SearchHitMatchEnum extends EnumClass {

  /// What matched: the name of the node, or the text extracted from the document. Name matches are listed before content matches. Absent on favourites. 
  @BuiltValueEnumConst(wireName: r'name')
  static const SearchHitMatchEnum byName = _$searchHitMatchEnum_byName;
  /// What matched: the name of the node, or the text extracted from the document. Name matches are listed before content matches. Absent on favourites. 
  @BuiltValueEnumConst(wireName: r'content')
  static const SearchHitMatchEnum content = _$searchHitMatchEnum_content;

  static Serializer<SearchHitMatchEnum> get serializer => _$searchHitMatchEnumSerializer;

  const SearchHitMatchEnum._(String name): super(name);

  static BuiltSet<SearchHitMatchEnum> get values => _$searchHitMatchEnumValues;
  static SearchHitMatchEnum valueOf(String name) => _$searchHitMatchEnumValueOf(name);
}

