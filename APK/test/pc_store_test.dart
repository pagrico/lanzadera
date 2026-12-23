import 'package:flutter_test/flutter_test.dart';
import 'package:lanzadera_movil/api.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  test('migra el PC guardado por la versión anterior de la app', () async {
    SharedPreferences.setMockInitialValues(
        {'host': '192.168.10.8', 'port': 47800, 'token': 't1', 'pcName': 'SALON'});
    final pcs = await PcStore.all();
    expect(pcs.single.name, 'SALON');
    expect((await PcStore.current())!.host, '192.168.10.8');
  });

  test('guarda varios PCs y cambia entre ellos', () async {
    SharedPreferences.setMockInitialValues({});
    await PcStore.save(SavedPc(id: 'a', name: 'SALON', host: '192.168.1.10', port: 47800, token: 't1'));
    await PcStore.save(SavedPc(id: 'b', name: 'PORTATIL', host: '192.168.1.11', port: 47800, token: 't2'));
    expect((await PcStore.all()).length, 2);
    expect((await PcStore.current())!.name, 'PORTATIL');
    await PcStore.setCurrent('a');
    expect((await PcStore.current())!.name, 'SALON');
    // Volver a emparejar el mismo PC (mismo id, otra IP) no lo duplica.
    await PcStore.save(SavedPc(id: 'a', name: 'SALON', host: '192.168.1.20', port: 47800, token: 't3'));
    expect((await PcStore.all()).length, 2);
    expect((await PcStore.current())!.token, 't3');
    await PcStore.remove('a');
    expect((await PcStore.all()).single.id, 'b');
    expect((await PcStore.current())!.id, 'b');
  });
}
