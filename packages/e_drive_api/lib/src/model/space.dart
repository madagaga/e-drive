//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:e_drive_api/src/model/space_capacity.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'space.g.dart';

/// Space
///
/// Properties:
/// * [id] 
/// * [name] 
/// * [driver] 
/// * [root] 
/// * [layout] 
/// * [readOnly] - True when changes are refused (the user's choice, or a read-only mount).
/// * [readOnlyReason] - Why the space is read-only. `mount`: the disk is mounted read-only (detected at each read, nothing is written, so a remount is picked up at once); `user`: marked read-only by the user. `mount` wins when both apply. Null when writable. 
/// * [status] 
/// * [lastScanAt] - Completion time of the last scan of the whole space.
/// * [scanInterval] - Period of the scheduled scan as a Go duration; `0s` means disabled.
/// * [createdAt] 
/// * [capacity] 
@BuiltValue()
abstract class Space implements Built<Space, SpaceBuilder> {
  @BuiltValueField(wireName: r'id')
  String get id;

  @BuiltValueField(wireName: r'name')
  String get name;

  @BuiltValueField(wireName: r'driver')
  SpaceDriverEnum get driver;
  // enum driverEnum {  local,  };

  @BuiltValueField(wireName: r'root')
  String get root;

  @BuiltValueField(wireName: r'layout')
  SpaceLayoutEnum get layout;
  // enum layoutEnum {  native,  };

  /// True when changes are refused (the user's choice, or a read-only mount).
  @BuiltValueField(wireName: r'read_only')
  bool get readOnly;

  /// Why the space is read-only. `mount`: the disk is mounted read-only (detected at each read, nothing is written, so a remount is picked up at once); `user`: marked read-only by the user. `mount` wins when both apply. Null when writable. 
  @BuiltValueField(wireName: r'read_only_reason')
  SpaceReadOnlyReasonEnum? get readOnlyReason;
  // enum readOnlyReasonEnum {  mount,  user,  ,  };

  @BuiltValueField(wireName: r'status')
  SpaceStatusEnum get status;
  // enum statusEnum {  active,  suspended,  offline,  };

  /// Completion time of the last scan of the whole space.
  @BuiltValueField(wireName: r'last_scan_at')
  DateTime? get lastScanAt;

  /// Period of the scheduled scan as a Go duration; `0s` means disabled.
  @BuiltValueField(wireName: r'scan_interval')
  String get scanInterval;

  @BuiltValueField(wireName: r'created_at')
  DateTime get createdAt;

  @BuiltValueField(wireName: r'capacity')
  SpaceCapacity? get capacity;

  Space._();

  factory Space([void updates(SpaceBuilder b)]) = _$Space;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(SpaceBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<Space> get serializer => _$SpaceSerializer();
}

class _$SpaceSerializer implements PrimitiveSerializer<Space> {
  @override
  final Iterable<Type> types = const [Space, _$Space];

  @override
  final String wireName = r'Space';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    Space object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'id';
    yield serializers.serialize(
      object.id,
      specifiedType: const FullType(String),
    );
    yield r'name';
    yield serializers.serialize(
      object.name,
      specifiedType: const FullType(String),
    );
    yield r'driver';
    yield serializers.serialize(
      object.driver,
      specifiedType: const FullType(SpaceDriverEnum),
    );
    yield r'root';
    yield serializers.serialize(
      object.root,
      specifiedType: const FullType(String),
    );
    yield r'layout';
    yield serializers.serialize(
      object.layout,
      specifiedType: const FullType(SpaceLayoutEnum),
    );
    yield r'read_only';
    yield serializers.serialize(
      object.readOnly,
      specifiedType: const FullType(bool),
    );
    yield r'read_only_reason';
    yield object.readOnlyReason == null ? null : serializers.serialize(
      object.readOnlyReason,
      specifiedType: const FullType.nullable(SpaceReadOnlyReasonEnum),
    );
    yield r'status';
    yield serializers.serialize(
      object.status,
      specifiedType: const FullType(SpaceStatusEnum),
    );
    yield r'last_scan_at';
    yield object.lastScanAt == null ? null : serializers.serialize(
      object.lastScanAt,
      specifiedType: const FullType.nullable(DateTime),
    );
    yield r'scan_interval';
    yield serializers.serialize(
      object.scanInterval,
      specifiedType: const FullType(String),
    );
    yield r'created_at';
    yield serializers.serialize(
      object.createdAt,
      specifiedType: const FullType(DateTime),
    );
    if (object.capacity != null) {
      yield r'capacity';
      yield serializers.serialize(
        object.capacity,
        specifiedType: const FullType.nullable(SpaceCapacity),
      );
    }
  }

  @override
  Object serialize(
    Serializers serializers,
    Space object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required SpaceBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.id = valueDes;
          break;
        case r'name':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.name = valueDes;
          break;
        case r'driver':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(SpaceDriverEnum),
          ) as SpaceDriverEnum;
          result.driver = valueDes;
          break;
        case r'root':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.root = valueDes;
          break;
        case r'layout':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(SpaceLayoutEnum),
          ) as SpaceLayoutEnum;
          result.layout = valueDes;
          break;
        case r'read_only':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.readOnly = valueDes;
          break;
        case r'read_only_reason':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(SpaceReadOnlyReasonEnum),
          ) as SpaceReadOnlyReasonEnum?;
          if (valueDes == null) continue;
          result.readOnlyReason = valueDes;
          break;
        case r'status':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(SpaceStatusEnum),
          ) as SpaceStatusEnum;
          result.status = valueDes;
          break;
        case r'last_scan_at':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(DateTime),
          ) as DateTime?;
          if (valueDes == null) continue;
          result.lastScanAt = valueDes;
          break;
        case r'scan_interval':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.scanInterval = valueDes;
          break;
        case r'created_at':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(DateTime),
          ) as DateTime;
          result.createdAt = valueDes;
          break;
        case r'capacity':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(SpaceCapacity),
          ) as SpaceCapacity?;
          if (valueDes == null) continue;
          result.capacity.replace(valueDes);
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  Space deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = SpaceBuilder();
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

class SpaceDriverEnum extends EnumClass {

  @BuiltValueEnumConst(wireName: r'local')
  static const SpaceDriverEnum local = _$spaceDriverEnum_local;

  static Serializer<SpaceDriverEnum> get serializer => _$spaceDriverEnumSerializer;

  const SpaceDriverEnum._(String name): super(name);

  static BuiltSet<SpaceDriverEnum> get values => _$spaceDriverEnumValues;
  static SpaceDriverEnum valueOf(String name) => _$spaceDriverEnumValueOf(name);
}

class SpaceLayoutEnum extends EnumClass {

  @BuiltValueEnumConst(wireName: r'native')
  static const SpaceLayoutEnum native_ = _$spaceLayoutEnum_native_;

  static Serializer<SpaceLayoutEnum> get serializer => _$spaceLayoutEnumSerializer;

  const SpaceLayoutEnum._(String name): super(name);

  static BuiltSet<SpaceLayoutEnum> get values => _$spaceLayoutEnumValues;
  static SpaceLayoutEnum valueOf(String name) => _$spaceLayoutEnumValueOf(name);
}

class SpaceReadOnlyReasonEnum extends EnumClass {

  /// Why the space is read-only. `mount`: the disk is mounted read-only (detected at each read, nothing is written, so a remount is picked up at once); `user`: marked read-only by the user. `mount` wins when both apply. Null when writable. 
  @BuiltValueEnumConst(wireName: r'mount')
  static const SpaceReadOnlyReasonEnum mount = _$spaceReadOnlyReasonEnum_mount;
  /// Why the space is read-only. `mount`: the disk is mounted read-only (detected at each read, nothing is written, so a remount is picked up at once); `user`: marked read-only by the user. `mount` wins when both apply. Null when writable. 
  @BuiltValueEnumConst(wireName: r'user')
  static const SpaceReadOnlyReasonEnum user = _$spaceReadOnlyReasonEnum_user;

  static Serializer<SpaceReadOnlyReasonEnum> get serializer => _$spaceReadOnlyReasonEnumSerializer;

  const SpaceReadOnlyReasonEnum._(String name): super(name);

  static BuiltSet<SpaceReadOnlyReasonEnum> get values => _$spaceReadOnlyReasonEnumValues;
  static SpaceReadOnlyReasonEnum valueOf(String name) => _$spaceReadOnlyReasonEnumValueOf(name);
}

class SpaceStatusEnum extends EnumClass {

  @BuiltValueEnumConst(wireName: r'active')
  static const SpaceStatusEnum active = _$spaceStatusEnum_active;
  @BuiltValueEnumConst(wireName: r'suspended')
  static const SpaceStatusEnum suspended = _$spaceStatusEnum_suspended;
  @BuiltValueEnumConst(wireName: r'offline')
  static const SpaceStatusEnum offline = _$spaceStatusEnum_offline;

  static Serializer<SpaceStatusEnum> get serializer => _$spaceStatusEnumSerializer;

  const SpaceStatusEnum._(String name): super(name);

  static BuiltSet<SpaceStatusEnum> get values => _$spaceStatusEnumValues;
  static SpaceStatusEnum valueOf(String name) => _$spaceStatusEnumValueOf(name);
}

