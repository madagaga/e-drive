//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:e_drive_api/src/model/receiving_folder_proposed.dart';
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'receiving_folder.g.dart';

/// ReceivingFolder
///
/// Properties:
/// * [enabled] 
/// * [spaceId] - Space of the folder (empty when it was never set).
/// * [spaceName] 
/// * [path] - Folder of the space (`/` for the root of the space).
/// * [includeSubfolders] 
/// * [problem] - Why uploads would be refused now (only while enabled), else null.
/// * [pending] - Entries waiting to be sorted.
/// * [proposed] 
@BuiltValue()
abstract class ReceivingFolder implements Built<ReceivingFolder, ReceivingFolderBuilder> {
  @BuiltValueField(wireName: r'enabled')
  bool get enabled;

  /// Space of the folder (empty when it was never set).
  @BuiltValueField(wireName: r'space_id')
  String get spaceId;

  @BuiltValueField(wireName: r'space_name')
  String get spaceName;

  /// Folder of the space (`/` for the root of the space).
  @BuiltValueField(wireName: r'path')
  String get path;

  @BuiltValueField(wireName: r'include_subfolders')
  bool get includeSubfolders;

  /// Why uploads would be refused now (only while enabled), else null.
  @BuiltValueField(wireName: r'problem')
  ReceivingFolderProblemEnum? get problem;
  // enum problemEnum {  offline,  read_only,  ,  };

  /// Entries waiting to be sorted.
  @BuiltValueField(wireName: r'pending')
  int get pending;

  @BuiltValueField(wireName: r'proposed')
  ReceivingFolderProposed? get proposed;

  ReceivingFolder._();

  factory ReceivingFolder([void updates(ReceivingFolderBuilder b)]) = _$ReceivingFolder;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(ReceivingFolderBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<ReceivingFolder> get serializer => _$ReceivingFolderSerializer();
}

class _$ReceivingFolderSerializer implements PrimitiveSerializer<ReceivingFolder> {
  @override
  final Iterable<Type> types = const [ReceivingFolder, _$ReceivingFolder];

  @override
  final String wireName = r'ReceivingFolder';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    ReceivingFolder object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'enabled';
    yield serializers.serialize(
      object.enabled,
      specifiedType: const FullType(bool),
    );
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
    yield r'path';
    yield serializers.serialize(
      object.path,
      specifiedType: const FullType(String),
    );
    yield r'include_subfolders';
    yield serializers.serialize(
      object.includeSubfolders,
      specifiedType: const FullType(bool),
    );
    yield r'problem';
    yield object.problem == null ? null : serializers.serialize(
      object.problem,
      specifiedType: const FullType.nullable(ReceivingFolderProblemEnum),
    );
    yield r'pending';
    yield serializers.serialize(
      object.pending,
      specifiedType: const FullType(int),
    );
    yield r'proposed';
    yield object.proposed == null ? null : serializers.serialize(
      object.proposed,
      specifiedType: const FullType.nullable(ReceivingFolderProposed),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    ReceivingFolder object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required ReceivingFolderBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'enabled':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.enabled = valueDes;
          break;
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
        case r'path':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.path = valueDes;
          break;
        case r'include_subfolders':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.includeSubfolders = valueDes;
          break;
        case r'problem':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(ReceivingFolderProblemEnum),
          ) as ReceivingFolderProblemEnum?;
          if (valueDes == null) continue;
          result.problem = valueDes;
          break;
        case r'pending':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.pending = valueDes;
          break;
        case r'proposed':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(ReceivingFolderProposed),
          ) as ReceivingFolderProposed?;
          if (valueDes == null) continue;
          result.proposed.replace(valueDes);
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  ReceivingFolder deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = ReceivingFolderBuilder();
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

class ReceivingFolderProblemEnum extends EnumClass {

  /// Why uploads would be refused now (only while enabled), else null.
  @BuiltValueEnumConst(wireName: r'offline')
  static const ReceivingFolderProblemEnum offline = _$receivingFolderProblemEnum_offline;
  /// Why uploads would be refused now (only while enabled), else null.
  @BuiltValueEnumConst(wireName: r'read_only')
  static const ReceivingFolderProblemEnum readOnly = _$receivingFolderProblemEnum_readOnly;

  static Serializer<ReceivingFolderProblemEnum> get serializer => _$receivingFolderProblemEnumSerializer;

  const ReceivingFolderProblemEnum._(String name): super(name);

  static BuiltSet<ReceivingFolderProblemEnum> get values => _$receivingFolderProblemEnumValues;
  static ReceivingFolderProblemEnum valueOf(String name) => _$receivingFolderProblemEnumValueOf(name);
}

