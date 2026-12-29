//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:e_drive_api/src/model/browse_item.dart';
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'recent_group.g.dart';

/// RecentGroup
///
/// Properties:
/// * [spaceId] 
/// * [spaceName] 
/// * [folderPath] - Path of the folder (`/` for the root of the space).
/// * [folderName] - Name of the folder (the name of the space for its root).
/// * [kindSummary] - Number of recent files of the folder per kind; the kinds without a file are absent.
/// * [count] - Number of recent files in the folder (among the newest files of the space).
/// * [updatedAt] - Modification time of the newest file of the group.
/// * [items] - The newest files of the group, newest first (at most `per_folder`).
@BuiltValue()
abstract class RecentGroup implements Built<RecentGroup, RecentGroupBuilder> {
  @BuiltValueField(wireName: r'space_id')
  String get spaceId;

  @BuiltValueField(wireName: r'space_name')
  String get spaceName;

  /// Path of the folder (`/` for the root of the space).
  @BuiltValueField(wireName: r'folder_path')
  String get folderPath;

  /// Name of the folder (the name of the space for its root).
  @BuiltValueField(wireName: r'folder_name')
  String get folderName;

  /// Number of recent files of the folder per kind; the kinds without a file are absent.
  @BuiltValueField(wireName: r'kind_summary')
  BuiltMap<String, int> get kindSummary;

  /// Number of recent files in the folder (among the newest files of the space).
  @BuiltValueField(wireName: r'count')
  int get count;

  /// Modification time of the newest file of the group.
  @BuiltValueField(wireName: r'updated_at')
  DateTime get updatedAt;

  /// The newest files of the group, newest first (at most `per_folder`).
  @BuiltValueField(wireName: r'items')
  BuiltList<BrowseItem> get items;

  RecentGroup._();

  factory RecentGroup([void updates(RecentGroupBuilder b)]) = _$RecentGroup;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(RecentGroupBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<RecentGroup> get serializer => _$RecentGroupSerializer();
}

class _$RecentGroupSerializer implements PrimitiveSerializer<RecentGroup> {
  @override
  final Iterable<Type> types = const [RecentGroup, _$RecentGroup];

  @override
  final String wireName = r'RecentGroup';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    RecentGroup object, {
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
    yield r'folder_path';
    yield serializers.serialize(
      object.folderPath,
      specifiedType: const FullType(String),
    );
    yield r'folder_name';
    yield serializers.serialize(
      object.folderName,
      specifiedType: const FullType(String),
    );
    yield r'kind_summary';
    yield serializers.serialize(
      object.kindSummary,
      specifiedType: const FullType(BuiltMap, [FullType(String), FullType(int)]),
    );
    yield r'count';
    yield serializers.serialize(
      object.count,
      specifiedType: const FullType(int),
    );
    yield r'updated_at';
    yield serializers.serialize(
      object.updatedAt,
      specifiedType: const FullType(DateTime),
    );
    yield r'items';
    yield serializers.serialize(
      object.items,
      specifiedType: const FullType(BuiltList, [FullType(BrowseItem)]),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    RecentGroup object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required RecentGroupBuilder result,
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
        case r'folder_path':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.folderPath = valueDes;
          break;
        case r'folder_name':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.folderName = valueDes;
          break;
        case r'kind_summary':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltMap, [FullType(String), FullType(int)]),
          ) as BuiltMap<String, int>;
          result.kindSummary.replace(valueDes);
          break;
        case r'count':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.count = valueDes;
          break;
        case r'updated_at':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(DateTime),
          ) as DateTime;
          result.updatedAt = valueDes;
          break;
        case r'items':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(BrowseItem)]),
          ) as BuiltList<BrowseItem>;
          result.items.replace(valueDes);
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  RecentGroup deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = RecentGroupBuilder();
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

