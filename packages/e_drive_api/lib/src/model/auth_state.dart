//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'auth_state.g.dart';

/// AuthState
///
/// Properties:
/// * [authenticated] 
/// * [setupRequired] 
@BuiltValue()
abstract class AuthState implements Built<AuthState, AuthStateBuilder> {
  @BuiltValueField(wireName: r'authenticated')
  bool get authenticated;

  @BuiltValueField(wireName: r'setup_required')
  bool get setupRequired;

  AuthState._();

  factory AuthState([void updates(AuthStateBuilder b)]) = _$AuthState;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(AuthStateBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<AuthState> get serializer => _$AuthStateSerializer();
}

class _$AuthStateSerializer implements PrimitiveSerializer<AuthState> {
  @override
  final Iterable<Type> types = const [AuthState, _$AuthState];

  @override
  final String wireName = r'AuthState';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    AuthState object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'authenticated';
    yield serializers.serialize(
      object.authenticated,
      specifiedType: const FullType(bool),
    );
    yield r'setup_required';
    yield serializers.serialize(
      object.setupRequired,
      specifiedType: const FullType(bool),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    AuthState object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required AuthStateBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'authenticated':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.authenticated = valueDes;
          break;
        case r'setup_required':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.setupRequired = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  AuthState deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = AuthStateBuilder();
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

