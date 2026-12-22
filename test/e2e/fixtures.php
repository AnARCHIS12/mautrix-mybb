<?php
// Accounts and a private forum for the end-to-end test.
declare(strict_types=1);
define('IN_MYBB', 1);
define('NO_ONLINE', 1);
chdir('/var/www/html');
require './global.php';
require_once MYBB_ROOT . 'inc/datahandlers/user.php';

foreach (['Matrix', 'Alice'] as $name) {
    $handler = new UserDataHandler('insert');
    $handler->set_data([
        'username' => $name, 'password' => getenv('E2E_PASSWORD'), 'password2' => getenv('E2E_PASSWORD'),
        'email' => strtolower($name) . '@example.org', 'email2' => strtolower($name) . '@example.org',
        'usergroup' => 2, 'regip' => '', 'profile_fields_editable' => true,
    ]);
    if (!$handler->validate_user()) {
        exit(implode(' ', $handler->get_friendly_errors()) . "\n");
    }
    $handler->insert_user();
}
// The robot must be exempt from post merging; group 5 only serves as the marker here.
$db->update_query('users', ['additionalgroups' => '5'], "username='Matrix'");
$db->update_query('settings', ['value' => '4,5'], "name='postmergeuignore'");
$fid = $db->insert_query('forums', ['name' => 'Secret', 'description' => '', 'type' => 'f', 'pid' => 1,
    'disporder' => 9, 'active' => 1, 'open' => 1, 'rules' => '', 'parentlist' => '']);
$db->update_query('forums', ['parentlist' => "1,$fid"], "fid='$fid'");
$db->insert_query('forumpermissions', ['fid' => $fid, 'gid' => 1, 'canview' => 0, 'canviewthreads' => 0]);
// The default flood delay would make the test very slow.
$db->update_query('settings', ['value' => '0'], "name='postfloodcheck'");
rebuild_settings();
$cache->update_forums();
$cache->update_forumpermissions();
echo "ok\n";
