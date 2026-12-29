//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:e_drive_api/src/model/node.dart';
import 'package:e_drive_api/src/model/file_kind.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'browse_item.g.dart';

/// BrowseItem
///
/// Properties:
/// * [spaceId] 
/// * [spaceName] 
/// * [parentPath] - Path of the folder that contains the file (`/` for the root of the space).
/// * [fileKind] 
/// * [node] 
@BuiltValue()
abstract class BrowseItem implements Built<BrowseItem, BrowseItemBuilder> {
  @BuiltValueField(wireName: r'space_id')
  String get spaceId;

  @BuiltValueField(wireName: r'space_name')
  String get spaceName;

  /// Path of the folder that contains the file (`/` for the root of the space).
  @BuiltValueField(wireName: r'parent_path')
  String get parentPath;

  @BuiltValueField(wireName: r'file_kind')
  FileKind get fileKind;
  // enum fileKindEnum {  images,  videos,  documents,  audio,  archives,  other,  };

  @BuiltValueField(wireName: r'node')
  Node get node;

  BrowseItem._();

  factory BrowseItem([void updates(BrowseItemBuilder b)]) = _$BrowseItem;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(BrowseItemBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<BrowseItem> get serializer => _$BrowseItemSerializer();
}

class _$BrowseItemSerializer implements PrimitiveSerializer<BrowseItem> {
  @override
  final Iterable<Type> types = const [BrowseItem, _$BrowseItem];

  @override
  final String wireName = r'BrowseItem';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    BrowseItem object, {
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
    yield r'file_kind';
    yield serializers.serialize(
      object.fileKind,
      specifiedType: const FullType(FileKind),
    );
    yield r'node';
    yield serializers.serialize(
      object.node,
      specifiedType: const FullType(Node),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    BrowseItem object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required BrowseItemBuilder result,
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
        case r'file_kind':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(FileKind),
          ) as FileKind;
          result.fileKind = valueDes;
          break;
        case r'node':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(Node),
          ) as Node;
          result.node.replace(valueDes);
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  BrowseItem deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = BrowseItemBuilder();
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

